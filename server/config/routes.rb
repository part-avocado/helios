# Every address goes to ApplicationController#route, which reads the method
# and path as the Worker did, so the site answers exactly as it did there.
# It is mounted, so the router never decodes the path: a path that isn't
# valid percent-encoding is answered as not found, not as an error.
Rails.application.routes.draw do
  mount ApplicationController.action(:route), at: "/"
end
